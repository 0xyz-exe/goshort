const form=document.querySelector('#shorten');
const result=document.querySelector('#result');
const status=document.querySelector('#status');
const themeButton=document.querySelector('#theme-toggle');
const themeKey='goshort-theme';
function applyTheme(theme){document.documentElement.dataset.theme=theme;themeButton.textContent=theme==='dark'?'Light theme':'Dark theme';themeButton.setAttribute('aria-label',`Switch to ${theme==='dark'?'light':'dark'} theme`);}
applyTheme(localStorage.getItem(themeKey)==='light'?'light':'dark');
themeButton.addEventListener('click',()=>{const next=document.documentElement.dataset.theme==='dark'?'light':'dark';localStorage.setItem(themeKey,next);applyTheme(next);});
form.addEventListener('reset',()=>{result.hidden=true;result.replaceChildren();status.textContent='';});
form.addEventListener('submit',async event=>{
  event.preventDefault();status.textContent='';result.hidden=true;
  const data=new FormData(form);const body={url:data.get('url')};
  if(data.get('custom_alias'))body.custom_alias=data.get('custom_alias');
  if(data.get('expires_at'))body.expires_at=new Date(data.get('expires_at')).toISOString();
  const submit=form.querySelector('button[type="submit"]');submit.disabled=true;submit.textContent='Creating…';
  try{
    const response=await fetch('/api/v1/links',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});
    const payload=await response.json();
    if(!response.ok)throw new Error(payload.error?.message||'Unable to create link.');
    const link=payload.data;result.replaceChildren();
    const label=document.createElement('p');label.className='result-label';label.textContent='Your short link is ready';
    const anchor=document.createElement('a');anchor.className='short-url';anchor.href=link.short_url;anchor.textContent=link.short_url;anchor.target='_blank';anchor.rel='noreferrer';
    const actions=document.createElement('div');actions.className='result-actions';
    const copy=document.createElement('button');copy.type='button';copy.textContent='Copy short link';copy.addEventListener('click',async()=>{try{await navigator.clipboard.writeText(link.short_url);copy.textContent='Copied!';}catch{status.textContent='Clipboard unavailable. Select and copy the link above.';}});
    const open=document.createElement('a');open.className='secondary';open.href=link.short_url;open.target='_blank';open.rel='noreferrer';open.textContent='Open link ↗';
    const original=document.createElement('button');original.type='button';original.className='secondary';original.textContent='Copy original URL';original.addEventListener('click',async()=>{try{await navigator.clipboard.writeText(link.original_url);original.textContent='Copied!';}catch{status.textContent='Clipboard unavailable.';}});
    actions.append(copy,open,original);result.append(label,anchor,actions);
    const note=document.createElement('p');note.className='management-note';note.textContent=`Save this management token now. It is shown only once: ${link.management_token}`;result.append(note);
    const manage=document.createElement('button');manage.type='button';manage.className='manage-link';manage.textContent='Manage this link';manage.addEventListener('click',()=>openManager(link.code,link.management_token));result.append(manage);result.hidden=false;
  }catch(error){status.textContent=error.message||'Network error. Please try again.';}
  finally{submit.disabled=false;submit.textContent='Shorten URL ↗';}
});
async function openManager(code,token){
  const headers={Authorization:`Bearer ${token}`};
  try{
    const [detailResponse,statsResponse]=await Promise.all([fetch(`/api/v1/links/${encodeURIComponent(code)}`,{headers}),fetch(`/api/v1/links/${encodeURIComponent(code)}/stats`,{headers})]);
    const detail=await detailResponse.json(),stats=await statsResponse.json();
    if(!detailResponse.ok||!statsResponse.ok)throw new Error('Unable to load link. Check its management token.');
    const dialog=document.createElement('dialog');dialog.className='manager';
    const title=document.createElement('h2');title.textContent=`Manage /s/${code}`;
    const target=document.createElement('p');target.textContent=`Destination: ${detail.data.original_url}`;
    const clicks=document.createElement('p');clicks.textContent=`Redirect requests: ${stats.data.click_count}`;
    const expiration=document.createElement('p');expiration.textContent=`Expires: ${detail.data.expires_at||'Never'}`;
    const state=document.createElement('p');state.textContent=`Status: ${detail.data.active===false?'Disabled':'Active'}`;
    const actions=document.createElement('div');actions.className='manager-actions';
    const toggle=document.createElement('button');toggle.type='button';toggle.textContent=detail.data.active===false?'Enable link':'Disable link';
    toggle.addEventListener('click',async()=>{const response=await fetch(`/api/v1/links/${encodeURIComponent(code)}`,{method:'PATCH',headers:{...headers,'Content-Type':'application/json'},body:JSON.stringify({active:detail.data.active===false})});if(!response.ok){status.textContent='Unable to update link.';return;}dialog.close();dialog.remove();status.textContent='Link status updated.';});
    const remove=document.createElement('button');remove.type='button';remove.className='danger';remove.textContent='Delete link';
    remove.addEventListener('click',async()=>{if(!window.confirm('Delete this link permanently?'))return;const response=await fetch(`/api/v1/links/${encodeURIComponent(code)}`,{method:'DELETE',headers});if(!response.ok){status.textContent='Unable to delete link.';return;}dialog.close();dialog.remove();status.textContent='Link deleted.';});
    const close=document.createElement('button');close.type='button';close.className='secondary';close.textContent='Close';close.addEventListener('click',()=>{dialog.close();dialog.remove();});
    actions.append(toggle,remove,close);dialog.append(title,target,clicks,expiration,state,actions);document.body.append(dialog);dialog.addEventListener('close',()=>dialog.remove(),{once:true});dialog.showModal();close.focus();
  }catch(error){status.textContent=error.message||'Unable to load link management.';}
}
